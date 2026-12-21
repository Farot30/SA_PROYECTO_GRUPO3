import jenkins.model.Jenkins
import hudson.security.HudsonPrivateSecurityRealm
import hudson.security.FullControlOnceLoggedInAuthorizationStrategy
import org.csanchez.jenkins.plugins.kubernetes.KubernetesCloud
import org.jenkinsci.plugins.workflow.job.WorkflowJob
import org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition
import hudson.plugins.git.GitSCM
import hudson.plugins.git.BranchSpec
import hudson.plugins.git.UserRemoteConfig

def jenkins = Jenkins.get()

// 1. Usuario admin + estrategia de autorizacion
if (!(jenkins.getSecurityRealm() instanceof HudsonPrivateSecurityRealm)) {
    def realm = new HudsonPrivateSecurityRealm(false)
    realm.createAccount("admin", "ticketera123")
    jenkins.setSecurityRealm(realm)
}

def strategy = new FullControlOnceLoggedInAuthorizationStrategy()
strategy.setAllowAnonymousRead(false)
jenkins.setAuthorizationStrategy(strategy)

// 2. Kubernetes Cloud en namespace plataforma
def existingCloud = jenkins.clouds.find { it.name == "kubernetes" }
if (existingCloud == null) {
    def k8sCloud = new KubernetesCloud("kubernetes")
    k8sCloud.setNamespace("plataforma")
    k8sCloud.setJenkinsUrl("http://jenkins.plataforma.svc.cluster.local:8080")
    k8sCloud.setJenkinsTunnel("jenkins.plataforma.svc.cluster.local:50000")
    k8sCloud.setContainerCapStr("10")
    jenkins.clouds.add(k8sCloud)
}

// 3. Job Pipeline ticketera-fase2
if (jenkins.getItem("ticketera-fase2") == null) {
    def job = jenkins.createProject(WorkflowJob, "ticketera-fase2")
    def userRemote = new UserRemoteConfig(
        "https://github.com/Farot30/SA_PROYECTO_GRUPO3.git",
        null,
        null,
        null
    )
    def scm = new GitSCM(
        [userRemote],
        [new BranchSpec("*/develop")],
        false,
        [],
        null,
        null,
        []
    )
    def flow = new CpsScmFlowDefinition(scm, "fase2/plataforma/jenkins/Jenkinsfile")
    flow.setLightweight(true)
    job.setDefinition(flow)
    job.save()
}

jenkins.save()
println("--> init-configure.groovy ejecutado correctamente.")
